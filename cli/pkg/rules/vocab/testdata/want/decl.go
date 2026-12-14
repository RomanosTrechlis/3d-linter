package fixture

// F8: in Go code a name is a Finding only where it is declared. References
// to names declared elsewhere (another package's API) are not ours to rename.

import (
	"net/http"

	client "example.com/sdk" // want "client"
)

type Customer struct { // want "Customer"
	Client *http.Client // want "Client"
	box    client.Box   // want "box"
}

func (customer *Customer) Fetch(clientID string) error { // want "customer" "client"
	req, _ := http.NewRequest("GET", "/", nil)
	req.Header.Set("Client", clientID)
	for _, box := range []int{} { // want "box"
		_ = box
	}
	_ = http.Client{Timeout: 0}
	return customer.Client.Do(req)
}

func use(c *Customer) {
	c.Fetch("")
	var boxes = c.box // want "boxes"
	_ = boxes
}
