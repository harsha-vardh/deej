//go:build !windows
// +build !windows

package deej

import "go.uber.org/zap"

func (sio *SerialIO) runLCDDisplay(logger *zap.SugaredLogger) {
	// The installed project targets Windows GSMTC for media metadata. On other
	// platforms the normal slider and audio control path remains unchanged.
	<-sio.displayStopChannel
}
