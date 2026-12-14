// F8 in Java: only declared names are Findings.
import java.net.http.HttpClient;

public class CustomerService { // want "Customer"
  private HttpClient client; // want "client"
  public CustomerService(String box) { // want "Customer" "box"
    this.client = HttpClient.newHttpClient();
  }
  void fetch(Request req) {
    var resp = client.send(req.box());
    for (String customer : req.list()) {} // want "customer"
  }
}
