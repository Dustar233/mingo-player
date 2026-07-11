package terminalUI

var Handlers map[byte]func()

func init() {
	Handlers = make(map[byte]func())
}

func Register(name byte, handler func()) {
	Handlers[name] = handler
}

func Check(key byte) {
	for name, handler := range Handlers {
		if handler != nil && key == name {
			handler()
			break
		}
	}
}
