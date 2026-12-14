// F8 in JavaScript: only declared names are Findings.
import Client from "sdk";

class Store extends Client {
  client = new Client(); // want "client"
  fetch(customer, { box }, ...boxes) { // want "customer" "box" "boxes"
    return this.client.send(customer.id, Client.box);
  }
}
const toBox = (x) => x.box; // want "Box"
