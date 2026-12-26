import { GitHubLink } from "./GitHubLink";
import "./footer.css";

const team = ["a100miles", "SULTE4", "MuzzOne333"];

export function Footer() {
  return <footer className="footer">{team.map(name => <GitHubLink key={name} name={name} />)}</footer>;
}
