"""Module docs about user. want "user"
More about user. want "user"
"""
x = """a user
user
last user""" + user  # want "user"
y = r'''user
user'''
z = f"""user {user}
user"""


def f():
    """The user starts here. want "user"
    user continues. want "user"
    ends with user"""  # want "user"
    w = """user
    user"""
    return user  # want "user"


class C:
    r'''A raw user docstring. want "user"
    second user line.'''  # want "user"


# user """ in a comment opens no string  # want "user"
v = """user
user"""
tail = user  # want "user"
