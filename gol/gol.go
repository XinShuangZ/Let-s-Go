package gol

//this file provides the ports

// Params provides the details of how to run the Game of Life and which image to load.
type Params struct {
	Turns       int
	Threads     int
	ImageWidth  int
	ImageHeight int
}

// Run starts the processing of Game of Life. It should initialise channels and goroutines.
func Run(p Params, events chan<- Event, keyPresses <-chan rune) {
	// IO control/state channels
	ioCommand := make(chan ioCommand)
	ioIdle := make(chan bool)

	// Data channels (shared between IO and distributor)
	filename := make(chan string)
	output := make(chan uint8)
	input := make(chan uint8)

	// IO goroutines
	ioChannels := ioChannels{
		command:  ioCommand,
		idle:     ioIdle,
		filename: filename,
		output:   output,
		input:    input,
	}
	go startIo(p, ioChannels)

	// Call distributor
	distributorChannels := distributorChannels{
		events:     events,
		ioCommand:  ioCommand,
		ioIdle:     ioIdle,
		ioFilename: filename,
		ioOutput:   output,
		ioInput:    input,
		keyPresses: keyPresses,
	}
	distributor(p, distributorChannels)
}
