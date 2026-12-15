package ws

// ArgsWSDispatcher -
type ArgsWSDispatcher struct {
	argsWebSocketDispatcher
}

// NewTestWSDispatcher -
func NewTestWSDispatcher(args ArgsWSDispatcher) (*websocketDispatcher, error) {
	wsArgs := argsWebSocketDispatcher{
		Dispatcher:         args.Dispatcher,
		Conn:               args.Conn,
		Marshaller:         args.Marshaller,
		MaxPushMessageSize: args.MaxPushMessageSize,
	}

	return newWebSocketDispatcher(wsArgs)
}

// WritePump -
func (wd *websocketDispatcher) WritePump() {
	wd.writePump()
}

// ReadPump -
func (wd *websocketDispatcher) ReadPump() {
	wd.readPump()
}

// ReadSendChannel -
func (wd *websocketDispatcher) ReadSendChannel() []byte {
	d := <-wd.send
	return d
}

// NumPendingMessages -
func (wd *websocketDispatcher) NumPendingMessages() int {
	return len(wd.send)
}

// SendChanCap is the capacity of the internal send buffer, exposed for tests
const SendChanCap = sendChanBuffSize
