# F8 in Python: only declared names are Findings.
import client  # an imported module is not ours to rename
from sdk import Box as Crate, Client


class CustomerStore(Client):  # want "Customer"
    client = None  # want "client"

    def fetch(self, req, box=Client.box, *customers):  # want "box" "customers"
        self.customer = req.customer  # want "customer"
        for box in req.items:  # want "box"
            client.send(box)
        return Crate()
