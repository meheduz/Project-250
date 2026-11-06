"use client";

import { useEffect, useState } from "react";
import { DashboardHeader, greetingFor } from "./components";

// The greeting depends on the visitor's clock, so it is chosen in the browser
// after the first render instead of on the server.
export function LiveDashboardHeader() {
  const [greeting, setGreeting] = useState("Welcome");
  useEffect(() => setGreeting(greetingFor(new Date().getHours())), []);
  return <DashboardHeader greeting={greeting} />;
}
