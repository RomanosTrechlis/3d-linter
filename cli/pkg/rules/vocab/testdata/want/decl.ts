// F8 in TypeScript: only declared names are Findings.
import { Client, Box as Crate } from "sdk";
import * as client from "sdk2"; // want "client"

export class CustomerStore extends Client { // want "Customer"
  private client: Client; // want "client"
  constructor(private customer: string) { super(); } // want "customer"
  fetch(req: Request, { box, key: renamed }: Opts): void { // want "box"
    const res = this.client.get(req.box);
    for (const customerId of res.items) {} // want "customer"
    new Crate();
  }
}

interface Box { size: number } // want "Box"
