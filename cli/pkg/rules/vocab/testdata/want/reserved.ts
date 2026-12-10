switch (selector) { // the bare reserved word is never a Finding
}
class Registry {} // nor is class
// a switch and a class in a comment are quiet too
const switchMode = 1; // want "switch"
const class_name = 2; // want "class"
const Switch = 3; // want "Switch"
const switches = 4; // want "switches"
const lambda = () => 1; // want "lambda"
let $class = 1; // want "class"
