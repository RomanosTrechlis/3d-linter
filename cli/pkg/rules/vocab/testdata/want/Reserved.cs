class Reserved {
    void Pick(int selector) {
        switch (selector) { // the bare reserved word is never a Finding
        }
        // a class in a comment is quiet too
        int switchMode = 1; // want "switch"
        int Switch = 2; // want "Switch"
        int classes = 3; // want "classes"
        var lambda = 4; // want "lambda"
    }
}
