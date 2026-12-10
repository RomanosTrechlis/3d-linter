# Allowed phrases

On one line: a callback function, a CALLBACK FUNCTION and two callback functions.
The avoid word last: a phone callback, two Phone Callbacks.
Three words: crash and burn, Crash And Burns, a foreign binding interface.

Wrapped onto the next line: a callback
function is allowed, and its plural: two callback
functions. A wrap at the first gap: crash
and burn. At the second gap: crash and
burn. At both gaps: crash
and
burn. In the middle: a foreign
binding interface, then a foreign binding
interface.

A hyphenated or camelCase name counts as one word: a callback-based API,
two callback URLs, a callback JavaScript function, the callback event-loop,
a foreign-binding interface.

Still Findings.

A longer name, then the rest: myCallback URL. <!-- want "Callback" -->

Alone: a callback. <!-- want "callback" -->
Plural alone: callbacks. <!-- want "callbacks" -->
Next to other words: a callback handler. <!-- want "callback" -->
Reversed order: function callback. <!-- want "callback" -->
Punctuation between: a callback, function pointers. <!-- want "callback" -->
Plural on a word that is not last: callbacks function. <!-- want "callbacks" -->
Only the first one: a callback near a callback function. <!-- want "callback" -->
An incomplete phrase: crash and recover. <!-- want "crash" -->
A different middle word: crash or burn. <!-- want "crash" -->
An extra word: crash and then burn. <!-- want "crash" -->
Two of three words: a binding interface. <!-- want "binding" -->
The other two: a foreign binding. <!-- want "binding" -->
A phrase of another Term: a callback subroutine. <!-- want "callback" -->
An identifier then prose: onCallback function. <!-- want "Callback" -->

A blank line splits the phrase: a callback <!-- want "callback" -->

function.

The next line starts with an identifier: a callback <!-- want "callback" -->
functionName is a field.
