import { Outlet } from "react-router-dom";
import Footer from "./Footer";
import Header from "./Header";

export default function MainLayout() {
    return (
        <div className="site-shell">
            <Header />
            <main className="site-main" id="main-content">
                <Outlet />
            </main>
            <Footer />
        </div>
    );
}