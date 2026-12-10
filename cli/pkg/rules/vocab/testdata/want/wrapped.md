# Wrapped use Terms

A use Term broken across a line is still canonical usage.

The second word wraps onto the next line: a vice
mark is canonical here.
The plural wraps too: two vice
marks stay canonical.
The first word is the avoid word, as in the requests docs: the
Transport
Adapters mount on a session.
Singular and lowercase: a transport
adapter is one too.

Still Findings.

The avoid word ends a line but an unrelated word starts the next: a mark <!-- want "mark" -->
of respect is not a vice mark.
Same for the first word of the Term: the Transport <!-- want "Transport" -->
layer is not an adapter.

A blank line separates the halves, so they are not adjacent lines: a vice

mark <!-- want "mark" -->

Transport <!-- want "Transport" -->

Adapters

The next line starts with an identifier, not prose: a vice
markCount is a counter. <!-- want "mark" -->
The same on the avoid side: an identifier ends the line, myTransport <!-- want "Transport" -->
Adapters follow.

The avoid word alone on its line:

mark <!-- want "mark" -->

An avoid word with nothing after it at the end of the file is flagged:

mark <!-- want "mark" -->
