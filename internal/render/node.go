package render

type attr uint16

const (
	attrBold attr = 1 << iota
	attrItalic
	attrStrike
	attrUnderline
	attrCode
	attrKbd
	attrMark
)

type token uint8

const (
	tokenNone token = iota
	tokenComment
	tokenKeyword
	tokenString
	tokenConstant
	tokenEntity
	tokenTag
	tokenVariable
	tokenInserted
	tokenDeleted
	tokenChanged
	tokenHunk
)

type imageRef struct {
	url    string
	alt    string
	link   string
	width  int
	height int
}

type inline struct {
	text  string
	attr  attr
	token token
	link  string
	brk   bool
	image *imageRef
}

type alignment uint8

const (
	alignLeft alignment = iota
	alignCentre
	alignRight
)

type block interface{}

type paragraph struct {
	inlines []inline
	align   alignment
}

type heading struct {
	level   int
	inlines []inline
}

type taskState uint8

const (
	taskNone taskState = iota
	taskOpen
	taskDone
)

type listItem struct {
	task   taskState
	blocks []block
}

type list struct {
	ordered bool
	start   int
	loose   bool
	items   []listItem
}

type quote struct {
	alert  string
	title  string
	blocks []block
}

type codeBlock struct {
	lang  string
	lines [][]inline
}

type tableCell struct {
	inlines []inline
	header  bool
	align   alignment
}

type table struct {
	rows     [][]tableCell
	headRows int
}

type rule struct{}

type details struct {
	open    bool
	summary []inline
	blocks  []block
}

type indented struct {
	blocks []block
}
