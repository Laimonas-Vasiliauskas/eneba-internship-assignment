import { useEffect, useRef } from "react";
import { ClipboardList, Gamepad2, LogOut, Search, ShoppingCart, UserRound } from "lucide-react";
import { Link, useLocation, useNavigate, useSearchParams } from "react-router-dom";
import { useAuthStore } from "../../features/auth/authStore";
import { useCartStore } from "../../features/cart/cartStore";

const browseLinks: { label: string; platform?: string; search?: string }[] = [
    { label: "Browse all" },
    { label: "PC", platform: "PC" },
    { label: "PlayStation", platform: "PlayStation 5" },
    { label: "Xbox", platform: "Xbox Series X|S" },
    { label: "Nintendo", platform: "Nintendo Switch" },
    { label: "Gift cards", search: "gift cards" },
];

export default function Header() {
    const location = useLocation();
    const navigate = useNavigate();
    const logoutAfterNavigation = useRef(false);
    const [searchParams] = useSearchParams();
    const activeSearch = searchParams.get("search") ?? "";
    const user = useAuthStore((state) => state.status === "authenticated" ? state.user : null);
    const logout = useAuthStore((state) => state.logout);
    const cartItemCount = useCartStore((state) =>
        state.items.reduce((count, item) => count + item.quantity, 0),
    );

    useEffect(() => {
        if (!logoutAfterNavigation.current || location.pathname !== "/") return;
        logoutAfterNavigation.current = false;
        logout();
    }, [location.pathname, logout]);

    function submitSearch(event: React.FormEvent<HTMLFormElement>) {
        event.preventDefault();
        const nextParams = new URLSearchParams(searchParams);
        const formData = new FormData(event.currentTarget);
        const search = String(formData.get("search") ?? "").trim();

        if (search) {
            nextParams.set("search", search);
        } else {
            nextParams.delete("search");
        }

        const query = nextParams.toString();
        navigate(`/products${query ? `?${query}` : ""}`);
    }

    return (
        <header className="site-header">
            <div className="container">
                <div className="header-main">
                    <Link className="brand" to="/" aria-label="Eneba Marketplace home">
                        <span className="brand-mark">
                            <Gamepad2 aria-hidden="true" size={23} strokeWidth={2.5} />
                        </span>
                        <span className="brand-name">Eneba</span>
                    </Link>

                    <form
                        className="header-search"
                        key={activeSearch}
                        role="search"
                        onSubmit={submitSearch}
                    >
                        <label className="visually-hidden" htmlFor="marketplace-search">
                            Search games and products
                        </label>
                        <input
                            id="marketplace-search"
                            name="search"
                            type="search"
                            placeholder="Search games, gift cards and more"
                            defaultValue={activeSearch}
                        />
                        <button type="submit" aria-label="Search">
                            <Search aria-hidden="true" size={21} />
                        </button>
                    </form>

                    <div className="header-actions">
                        <Link
                            className="header-action cart-action"
                            to="/cart"
                            aria-label={`Shopping cart${cartItemCount > 0
                                ? `, ${cartItemCount} ${cartItemCount === 1 ? "item" : "items"}`
                                : ""}`}
                        >
                            <ShoppingCart aria-hidden="true" size={22} />
                            <span className="cart-label">Cart</span>
                            {cartItemCount > 0 && (
                                <span className="cart-count" aria-hidden="true">
                                    {cartItemCount > 99 ? "99+" : cartItemCount}
                                </span>
                            )}
                        </Link>
                        {user ? (
                            <div className="header-account">
                                <span
                                    className="header-action header-user"
                                    role="img"
                                    aria-label={`Signed in as ${user.email}`}
                                    title={user.email}
                                >
                                    <UserRound aria-hidden="true" size={20} />
                                    <span className="header-user-email">{user.email}</span>
                                </span>
                                <Link className="header-action header-orders" to="/orders" aria-label="Order history">
                                    <ClipboardList aria-hidden="true" size={20} />
                                    <span className="header-orders-label">Orders</span>
                                </Link>
                                <button
                                    className="header-action header-logout"
                                    type="button"
                                    aria-label="Log out"
                                    onClick={() => {
                                        if (location.pathname === "/") {
                                            logout();
                                            return;
                                        }

                                        logoutAfterNavigation.current = true;
                                        navigate("/", { replace: true });
                                    }}
                                >
                                    <LogOut aria-hidden="true" size={19} />
                                    <span className="header-logout-label">Log out</span>
                                </button>
                            </div>
                        ) : (
                            <Link className="header-action login-action" to="/login">
                                <UserRound aria-hidden="true" size={20} />
                                <span>Log in</span>
                            </Link>
                        )}
                    </div>
                </div>

                <div className="secondary-nav-container">
                    <nav className="secondary-nav" aria-label="Browse products">
                        {browseLinks.map(({ label, platform, search }) => {
                            const params = new URLSearchParams();
                            if (platform) params.set("platform", platform);
                            if (search) params.set("search", search);
                            const query = params.toString();

                            return (
                                <Link
                                    className="secondary-nav-link"
                                    key={label}
                                    to={`/products${query ? `?${query}` : ""}`}
                                >
                                    {label}
                                </Link>
                            );
                        })}
                    </nav>
                </div>
            </div>
        </header>
    );
}