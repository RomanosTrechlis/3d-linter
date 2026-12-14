// F8 in C#: only declared names are Findings.
using System.Net.Http;

public class CustomerService { // want "Customer"
  private HttpClient client; // want "client"
  public string Box { get; set; } // want "Box"
  public CustomerService(HttpClient http) { // want "Customer"
    client = http;
  }
  public void Fetch(Request req) {
    var resp = client.GetAsync(req.Box);
    foreach (var customer in req.List) {} // want "customer"
  }
}
