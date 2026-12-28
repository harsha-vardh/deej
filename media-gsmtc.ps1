# Streams Windows Global System Media Transport Controls session metadata as
# one JSON record per second. Apps that publish GSMTC sessions are discovered
# dynamically; no player names are hardcoded.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime

$asTaskMethod = [System.WindowsRuntimeSystemExtensions].GetMethods() |
    Where-Object { $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 } |
    Select-Object -First 1

function Await-WinRT($Operation, [Type]$ResultType) {
    if ($null -eq $Operation) { return $null }
    $task = $asTaskMethod.MakeGenericMethod($ResultType).Invoke($null, @($Operation))
    return $task.GetAwaiter().GetResult()
}

$managerType = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager, Windows.Media.Control, ContentType=WindowsRuntime]
$manager = Await-WinRT ($managerType.GetMethod('RequestAsync').Invoke($null, @())) $managerType
$mediaType = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties, Windows.Media.Control, ContentType=WindowsRuntime]
$timelineState = $null

while ($true) {
    $record = [ordered]@{ title = ''; appName = ''; percent = -1; hasProgress = $false; hasMetadata = $false; playing = $false }
    try {
        $current = $manager.GetCurrentSession()
        $currentAppId = if ($null -ne $current) { [string]$current.SourceAppUserModelId } else { '' }
        $candidates = @()

        foreach ($session in @($manager.GetSessions())) {
            try {
                $playback = $session.GetPlaybackInfo()
                $status = $playback.PlaybackStatus.ToString()
                if ($status -ne 'Playing' -and $status -ne 'Paused') { continue }

                $appId = [string]$session.SourceAppUserModelId
                $appName = $appId
                if ($appName.Contains('!')) { $appName = $appName.Split('!')[0] }

                $title = ''
                $artist = ''
                try {
                    $properties = Await-WinRT ($session.TryGetMediaPropertiesAsync()) $mediaType
                    $title = [string]$properties.Title
                    $artist = [string]$properties.Artist
                } catch {
                    # Some sessions expose playback but not media properties.
                }
                if (-not [string]::IsNullOrWhiteSpace($artist)) {
                    if ([string]::IsNullOrWhiteSpace($title)) { $title = $artist }
                    else { $title = "$artist - $title" }
                }
                $hasMetadata = -not [string]::IsNullOrWhiteSpace($title)
                if (-not $hasMetadata) { $title = $appName }

                $score = if ($status -eq 'Playing') { 100 } else { 50 }
                if ($appId -eq $currentAppId) { $score += 10 }
                if ($hasMetadata) { $score += 1 }
                $candidate = [ordered]@{
                    appId = $appId
                    appName = $appName
                    title = $title
                    hasMetadata = $hasMetadata
                    status = $status
                    score = $score
                    percent = -1
                    hasProgress = $false
                    positionMs = -1.0
                    durationMs = 0.0
                    playbackRate = 1.0
                }

                try {
                    $timeline = $session.GetTimelineProperties()
                    $duration = ($timeline.EndTime - $timeline.StartTime).TotalMilliseconds
                    $position = ($timeline.Position - $timeline.StartTime).TotalMilliseconds
                    $candidate.positionMs = $position
                    $candidate.durationMs = $duration
                    try {
                        if ($null -ne $playback.PlaybackRate) {
                            $rate = [double]$playback.PlaybackRate.Value
                            if ($rate -gt 0 -and $rate -lt 8) { $candidate.playbackRate = $rate }
                        }
                    } catch { }
                    if ($duration -gt 0 -and $position -ge 0) {
                        $candidate.hasProgress = $true
                    }
                } catch {
                    # Keep the title if this session does not publish a timeline.
                }
                $candidates += [PSCustomObject]$candidate
            } catch {
                # A session can disappear while its properties are being read.
            }
        }

        if ($candidates.Count -gt 0) {
            $selected = $candidates | Sort-Object score -Descending | Select-Object -First 1
            $record.title = $selected.title
            $record.appName = $selected.appName
            $record.hasMetadata = $selected.hasMetadata
            $record.playing = $true
            if ($selected.hasProgress) {
                $now = [DateTimeOffset]::UtcNow
                $position = [double]$selected.positionMs
                $isPlaying = $selected.status -eq 'Playing'
                $stateKey = "$($selected.appId)|$($selected.title)"
                if ($isPlaying -and $null -ne $timelineState -and $timelineState.Key -eq $stateKey -and $timelineState.Playing) {
                    $elapsed = ($now - $timelineState.SampledAt).TotalMilliseconds
                    if ($elapsed -lt 0) { $elapsed = 0 }
                    if ($elapsed -gt 5000) { $elapsed = 5000 }
                    $predicted = $timelineState.PositionMs + ($elapsed * [double]$selected.playbackRate)
                    # A large difference means the player sought or changed
                    # tracks. Otherwise advance from our prior sample, even if
                    # the player's raw timeline position has not refreshed.
                    $rawMovement = [Math]::Abs($position - $timelineState.RawPositionMs)
                    $rawPredictionDifference = [Math]::Abs($position - $predicted)
                    if ($rawMovement -gt 1500 -and $rawPredictionDifference -gt 1500) { $predicted = $position }
                    else { $predicted = [Math]::Max($position, $predicted) }
                    $position = $predicted
                }
                $timelineState = [ordered]@{
                    Key = $stateKey
                    PositionMs = $position
                    RawPositionMs = [double]$selected.positionMs
                    SampledAt = $now
                    Playing = $isPlaying
                }
                $record.percent = [Math]::Max(0, [Math]::Min(100, [int][Math]::Round(100.0 * $position / [double]$selected.durationMs)))
                $record.hasProgress = $true
            } else {
                $timelineState = $null
            }
        } else {
            $timelineState = $null
        }
    } catch {
        # Report unavailable rather than manufacturing playback information.
    }

    [Console]::Out.WriteLine(($record | ConvertTo-Json -Compress))
    [Console]::Out.Flush()
    Start-Sleep -Milliseconds 500
}
