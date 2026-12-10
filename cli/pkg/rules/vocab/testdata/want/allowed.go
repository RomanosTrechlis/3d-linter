package fixture

var callback_function int // allowed phrase as an identifier
var callbackFunction int  // camelCase
var CallbackFunction int  // PascalCase
var CALLBACK_FUNCTION int // case does not matter
var callbackFunctions int // plural on the last word
var phoneCallbacks int    // avoid word last
var crash_and_burn int    // three words
var crashAndBurn int      // three words
var foreignBindingInterface int

var callback int        // want "callback"
var myCallback int      // want "Callback"
var callback_count int  // want "callback"
var crashAndRecover int // want "crash"

// A callback function in a comment is allowed too.
// A callback in a comment is not. want "callback"
var addCallbackFunction int // allowed phrase inside a longer identifier
