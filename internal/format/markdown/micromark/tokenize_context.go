package micromark

import (
	"slices"
	"unicode/utf16"
)

// TokenizeContext is a tokenizer: its events, its position, and the parser it belongs to.
type TokenizeContext struct {
	Previous         Code
	ContainerState   *ContainerState
	Events           []Event
	Parser           *ParseContext
	CurrentConstruct *Construct
	Interrupt        bool

	contentTypeTextTrailing           bool
	gfmTasklistFirstContentOfListItem bool
	gfmTableDynamicInterruptHack      bool

	point                Point
	columnStart          map[int]int
	resolveAllConstructs []resolvable
	chunks               []Chunk
	stack                []*Token
	consumed             bool
	state                State
	initialize           *InitialConstruct
	effects              *Effects
	expectedCode         Code

	// initialContainerState and initialSelf are the container state and the `this` the tokenizer starts
	// with, held here so that starting one allocates neither (#vbjv3d6).
	initialContainerState ContainerState
	initialSelf           Self
}

// createTokenizer is upstream's createTokenizer, micromark/lib/create-tokenizer.js.
//
// from sets the point before the first character; later lines are indented with defineSkip.
func createTokenizer(parser *ParseContext, initialize *InitialConstruct, from *Point) *TokenizeContext {
	context := parser.memory.tokenizer()
	context.Previous = CodeEof
	context.ContainerState = &context.initialContainerState
	context.Parser = parser
	context.consumed = true
	context.initialize = initialize
	context.point = Point{bufferIndex: -1, index: 0, Line: 1, Column: 1, Offset: 0}
	if from != nil {
		if from.Line != 0 {
			context.point.Line = from.Line
		}
		if from.Column != 0 {
			context.point.Column = from.Column
		}
		context.point.Offset = from.Offset
	}

	context.initialSelf = Self{TokenizeContext: context}
	context.state = initialize.Tokenize(&context.initialSelf, context.effects)

	if initialize.ResolveAll != nil {
		context.resolveAllConstructs = append(context.resolveAllConstructs, resolvable{initialize: initialize})
	}

	return context
}

// newTokenizeContext is a tokenizer with only its effects and its column map, which a Memory keeps
// across parses (#vbjv3d6).
func newTokenizeContext() *TokenizeContext {
	context := &TokenizeContext{columnStart: map[int]int{}}
	context.effects = &Effects{
		Attempt:   context.constructFactory(context.onSuccessfulConstruct, false),
		Check:     context.constructFactory(context.onSuccessfulCheck, false),
		Consume:   context.consume,
		Enter:     context.enter,
		Exit:      context.exit,
		Interrupt: context.constructFactory(context.onSuccessfulCheck, true),
		tokenizer: context,
	}
	return context
}

// release zeroes the tokenizer for its next parse, keeping its effects, its column map, cleared, and its
// stack's array, which no other slice shares (restore copies into it).
func (context *TokenizeContext) release() {
	clear(context.columnStart)
	clear(context.stack[:cap(context.stack)])
	*context = TokenizeContext{columnStart: context.columnStart, effects: context.effects, stack: context.stack[:0]}
}

// Write feeds chunks to the tokenizer. Upstream's context.write: events come back once the last chunk is
// the end of input, and an empty list before that.
func (context *TokenizeContext) Write(slice []Chunk) []Event {
	context.chunks = pushChunks(context.chunks, slice)

	context.main()

	// Exit if we’re not done, resolve might change stuff.
	if last := context.chunks[len(context.chunks)-1]; last.IsText || last.Code != CodeEof {
		return nil
	}

	context.addResult(resolvable{initialize: context.initialize}, 0)

	// Otherwise, resolve, and exit.
	context.Events = resolveAllEntries(context.resolveAllConstructs, context.Events, context)

	return context.Events
}

// SliceSerialize is the source text of a token.
func (context *TokenizeContext) SliceSerialize(token *Token, expandTabs bool) string {
	return serializeChunks(context.SliceStream(token), expandTabs)
}

// SliceStream is the chunks of a token.
func (context *TokenizeContext) SliceStream(token *Token) []Chunk {
	return sliceChunks(context.chunks, token)
}

// Now is the current point.
func (context *TokenizeContext) Now() Point {
	return context.point
}

// DefineSkip records that lines starting at value's line start at value's column.
func (context *TokenizeContext) DefineSkip(value Point) {
	context.columnStart[value.Line] = value.Column
	context.accountForPotentialSkip()
}

// main is the main loop. `index` and `bufferIndex` in point are modified by consume.
func (context *TokenizeContext) main() {
	for context.point.index < len(context.chunks) {
		chunk := context.chunks[context.point.index]

		// If we’re in a buffer chunk, loop through it.
		if chunk.IsText {
			chunkIndex := context.point.index

			if context.point.bufferIndex < 0 {
				context.point.bufferIndex = 0
			}

			for context.point.index == chunkIndex && context.point.bufferIndex < len(chunk.Text) {
				context.goCode(Code(chunk.Text[context.point.bufferIndex]))
			}
		} else {
			context.goCode(chunk.Code)
		}
	}
}

// goCode deals with one code. Upstream's go.
//
// Upstream's development build asserts that the previous code was consumed. The production build, which
// the bundle carries, does not, and the fork's liquid construct depends on that: its mayClose returns a
// state without consuming, so the same code is fed again to the state it returned. So neither consume
// check is ported; the remaining panics guard invariants whose failure is a porting bug.
func (context *TokenizeContext) goCode(code Code) {
	context.consumed = false
	context.expectedCode = code
	if context.state == nil {
		// Invariant: a state returns nil only once it has consumed the end of file, the last chunk, so main
		// has no code left to feed; upstream's development build asserts the same.
		panic("micromark: expected state")
	}
	context.state = context.state(code)
}

func (context *TokenizeContext) consume(code Code) {
	if code != context.expectedCode {
		// Invariant: a construct consumes only the code its state was just handed, as upstream's development
		// build asserts, so a mismatch is a porting bug, never something the input can cause.
		panic("micromark: expected given code to equal expected code")
	}

	if markdownLineEnding(code) {
		context.point.Line++
		context.point.Column = 1
		if code == CodeCarriageReturnLineFeed {
			context.point.Offset += 2
		} else {
			context.point.Offset++
		}
		context.accountForPotentialSkip()
	} else if code != CodeVirtualSpace {
		context.point.Column++
		context.point.Offset++
	}

	// Not in a string chunk.
	if context.point.bufferIndex < 0 {
		context.point.index++
	} else {
		context.point.bufferIndex++

		// At end of string chunk.
		if context.point.bufferIndex == len(context.chunks[context.point.index].Text) {
			context.point.bufferIndex = -1
			context.point.index++
		}
	}

	// Expose the previous character.
	context.Previous = code

	// Mark as consumed.
	context.consumed = true
}

func (context *TokenizeContext) enter(tokenType string, token *Token) *Token {
	// enteredToken is the caller's token, or a fresh one from memory when it passed none.
	enteredToken := token
	if enteredToken == nil {
		enteredToken = context.Parser.memory.tokens().New(Token{})
	}
	enteredToken.Type = tokenType
	enteredToken.Start = context.Now()

	context.Events = append(context.Events, Event{Enter: true, Token: enteredToken, Context: context})

	context.stack = append(context.stack, enteredToken)

	return enteredToken
}

func (context *TokenizeContext) exit(tokenType string) *Token {
	if len(context.stack) == 0 {
		// Invariant: every construct exits only the tokens it entered, so an exit always has an open token
		// on the stack; upstream's development build asserts the same.
		panic("micromark: cannot close w/o open tokens")
	}
	token := context.stack[len(context.stack)-1]
	context.stack = context.stack[:len(context.stack)-1]
	token.End = context.Now()

	if tokenType != token.Type {
		// Invariant: constructs exit their tokens in the reverse order they entered them, as upstream's
		// development build asserts, so the type named is always the innermost open token's.
		panic("micromark: expected exit token to match current token, got " + tokenType + " for " + token.Type)
	}

	context.Events = append(context.Events, Event{Enter: false, Token: token, Context: context})

	return token
}

func (context *TokenizeContext) onSuccessfulConstruct(construct *Construct, storeInformation *storeInformation) {
	context.addResult(resolvable{construct: construct}, storeInformation.from)
}

func (context *TokenizeContext) onSuccessfulCheck(_ *Construct, storeInformation *storeInformation) {
	storeInformation.restore()
}

// constructFactory is upstream's constructFactory: attempt, check and interrupt differ in what happens on
// success and in whether constructs see `interrupt: true`.
func (context *TokenizeContext) constructFactory(
	onReturn func(*Construct, *storeInformation),
	interrupt bool,
) func(Constructs, State, State) State {
	return func(constructs Constructs, returnState State, bogusState State) State {
		run := context.Parser.memory.attempt()
		run.context, run.onReturn, run.interrupt = context, onReturn, interrupt
		run.returnState, run.bogusState = returnState, bogusState

		switch typed := constructs.(type) {
		case ConstructList:
			return run.handleListOfConstructs(typed)
		case *Construct:
			run.single[0] = typed
			return run.handleListOfConstructs(run.single[:])
		case *ConstructRecord:
			return run.handleMapOfConstructs(typed)
		default:
			// Invariant: Constructs is sealed by its unexported isConstructs method, and the three types
			// above are the only ones that have it.
			panic("micromark: unknown constructs")
		}
	}
}

// newAttempt is an attempt with its states bound and every other field zero.
func newAttempt() *attempt {
	run := &attempt{}
	run.ok, run.nok, run.start, run.startMap = run.succeed, run.fail, run.startPending, run.startRecord
	return run
}

func (context *TokenizeContext) addResult(entry resolvable, from int) {
	construct := entry.construct
	resolveAll := entry.resolveAll()
	if resolveAll != nil && !slices.Contains(context.resolveAllConstructs, entry) {
		context.resolveAllConstructs = append(context.resolveAllConstructs, entry)
	}

	if construct != nil && construct.Resolve != nil {
		resolved := construct.Resolve.Resolve(context.Parser.memory.copyEvents(context.Events[from:]), context)
		context.Events = spliceEvents(context.Events, from, len(context.Events)-from, resolved)
	}

	if construct != nil && construct.ResolveTo != nil {
		context.Events = construct.ResolveTo.Resolve(context.Events, context)
	}
}

func (context *TokenizeContext) store() storeInformation {
	return storeInformation{
		from:             len(context.Events),
		context:          context,
		point:            context.Now(),
		previous:         context.Previous,
		currentConstruct: context.CurrentConstruct,
		stack:            context.Parser.memory.copyStack(context.stack),
	}
}

// accountForPotentialSkip moves the current point a bit forward in the line when it’s on a column skip.
func (context *TokenizeContext) accountForPotentialSkip() {
	if column, defined := context.columnStart[context.point.Line]; defined && context.point.Column < 2 {
		context.point.Column = column
		context.point.Offset += column - 1
	}
}

// sliceChunks gets the chunks from a slice of chunks in the range of a token.
func sliceChunks(chunks []Chunk, token *Token) []Chunk {
	startIndex := token.Start.index
	startBufferIndex := token.Start.bufferIndex
	endIndex := token.End.index
	endBufferIndex := token.End.bufferIndex
	var view []Chunk

	if startIndex == endIndex {
		// A token opened right after a line ending, as liquid's data is, starts at a chunk nothing has read from yet,
		// whose buffer index is still -1: its first character. Upstream's slice takes the -1 as the last character
		// and answers nothing there, where Go's panics (#4cv2avk).
		from := max(startBufferIndex, 0)
		view = []Chunk{textChunk(chunks[startIndex].Text[from:max(endBufferIndex, from)])}
	} else {
		view = slices.Clone(chunks[startIndex:endIndex])

		if startBufferIndex > -1 {
			head := view[0]
			if head.IsText {
				view[0] = textChunk(head.Text[startBufferIndex:])
			} else {
				view = view[1:]
			}
		}

		if endBufferIndex > 0 {
			view = append(view, textChunk(chunks[endIndex].Text[:endBufferIndex]))
		}
	}

	return view
}

// serializeChunks gets the string value of a slice of chunks.
func serializeChunks(chunks []Chunk, expandTabs bool) string {
	var result []uint16
	atTab := false

	for _, chunk := range chunks {
		if chunk.IsText {
			result = append(result, chunk.Text...)
		} else {
			switch chunk.Code {
			case CodeCarriageReturn:
				result = append(result, '\r')
			case CodeLineFeed:
				result = append(result, '\n')
			case CodeCarriageReturnLineFeed:
				result = append(result, '\r', '\n')
			case CodeHorizontalTab:
				if expandTabs {
					result = append(result, ' ')
				} else {
					result = append(result, '\t')
				}
			case CodeVirtualSpace:
				if !expandTabs && atTab {
					continue
				}
				result = append(result, ' ')
			default:
				// Currently only replacement character.
				result = append(result, uint16(chunk.Code))
			}
		}

		atTab = !chunk.IsText && chunk.Code == CodeHorizontalTab
	}

	return string(utf16.Decode(result))
}
