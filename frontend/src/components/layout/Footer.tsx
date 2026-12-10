import { Link } from "react-router-dom";

const currentYear = new Date().getFullYear();

export default function Footer() {
    return (
        <footer className="site-footer">
            <div className="container footer-content">
                <Link className="footer-brand" to="/">
                    Eneba Marketplace
                </Link>
                <nav className="footer-links" aria-label="Footer navigation">
                    <Link to="/">Browse games</Link>
                    <Link to="/?category=pc">PC games</Link>
                    <Link to="/?category=gift-cards">Gift cards</Link>
                </nav>
                <p className="copyright">
                    © {currentYear} Eneba Marketplace. All rights reserved.
                </p>
            </div>
        </footer>
    );
}