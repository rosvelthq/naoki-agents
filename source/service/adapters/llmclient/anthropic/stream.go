package anthropic

func emitDegradedStream(onDelta func(string), content string) {
	if onDelta == nil || content == "" {
		return
	}
	onDelta(content)
}
