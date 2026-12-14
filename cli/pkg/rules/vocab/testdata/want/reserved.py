f = lambda x: x
# a lambda in a comment is quiet too
lambda_cache = {}  # want "lambda"
Lambda = 1  # want "Lambda"
lambdas = []  # want "lambdas"
switch = 1  # want "switch"
switches = 2  # want "switches"
class Registry:
    pass
class_name = "x"  # want "class"
# `_` is part of the name: these are identifiers, not the reserved word.
lambda_ = 0.1  # want "lambda"
class_ = "a"  # want "class"
x.__class__ = 1  # an attribute only referenced is not a Finding (F8)
self.__class__ = 1  # want "class"
