class Reserved {
    void pick(int selector) {
        switch (selector) { // the bare reserved word is never a Finding
        }
        // a class in a comment is quiet too
        int switchMode = 1; // want "switch"
        int Class = 2; // want "Class"
        int classes = 3; // want "classes"
        Runnable lambda = () -> {}; // want "lambda"
    }
}
