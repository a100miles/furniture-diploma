import { Icon } from "../ui/Icon";
import { Wordmark } from "../ui/Wordmark";
import "./landing.css";

export function Landing() {
  return (
    <div className="landing">
      <header>
        <Wordmark />
      </header>
      <main className="hero">
        <div className="invitation">
          <h1>Make room for<br /> better living.</h1>
          <p>Discover furniture that fits your space and bring your interior ideas to life.</p>
          <a className="primary" href="/planner">Start planning <Icon name="arrow" size={22} /></a>
        </div>
        <div className="watercolor" role="img" aria-label="Watercolor of a sunlit timber house surrounded by trees" />
      </main>
    </div>
  );
}
