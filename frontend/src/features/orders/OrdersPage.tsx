import { useEffect, useState } from "react";
import { Copy, PackageCheck } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import { ApiError, getOrders } from "../../services/api";
import type { UserOrder } from "../../services/api";
import { useAuthStore } from "../auth/authStore";
import "./orders.css";

function formatMinorPrice(amount: number, currency: string): string {
    const formatter = new Intl.NumberFormat(undefined, { style: "currency", currency });
    const fractionDigits = formatter.resolvedOptions().maximumFractionDigits ?? 2;
    return formatter.format(amount / 10 ** fractionDigits);
}

function formatOrderDate(value: string): string {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;

    return new Intl.DateTimeFormat(undefined, {
        dateStyle: "medium",
        timeStyle: "short",
    }).format(date);
}

function OrderCard({ order }: { order: UserOrder }) {
    const [copyResult, setCopyResult] = useState<{ key: string; message: string } | null>(null);

    async function copyKey(key: string) {
        try {
            if (!navigator.clipboard?.writeText) throw new Error("Clipboard is unavailable");
            await navigator.clipboard.writeText(key);
            setCopyResult({ key, message: "Copied" });
        } catch {
            setCopyResult({ key, message: "Copy failed" });
        }
    }

    return (
        <article className="order-card" aria-labelledby={`order-title-${order.order_id}`}>
            <header className="order-card__header">
                <div>
                    <h2 id={`order-title-${order.order_id}`}>Order #{order.order_id}</h2>
                    <time dateTime={order.created_at}>{formatOrderDate(order.created_at)}</time>
                </div>
                <span className="order-status">{order.status}</span>
            </header>

            <div className="order-card__items">
                {order.items.map((item, index) => (
                    <section className="order-item" key={`${item.product_id}-${item.seller_name}-${index}`}>
                        <div className="order-item__details">
                            <h3>{item.product_name}</h3>
                            <p>Seller: {item.seller_name}</p>
                            <p>Quantity: {item.quantity}</p>
                            <p>Unit price: {formatMinorPrice(item.unit_price_minor, order.currency)}</p>
                        </div>
                        <div className="order-item__keys">
                            <h4>Digital keys</h4>
                            {item.keys.length > 0 ? (
                                <ul>
                                    {item.keys.map((digitalKey) => (
                                        <li className="order-key" key={digitalKey}>
                                            <code>{digitalKey}</code>
                                            <button type="button" onClick={() => void copyKey(digitalKey)}>
                                                <Copy aria-hidden="true" size={16} />
                                                {copyResult?.key === digitalKey ? copyResult.message : "Copy"}
                                            </button>
                                        </li>
                                    ))}
                                </ul>
                            ) : (
                                <p>No digital keys are available for this item.</p>
                            )}
                        </div>
                    </section>
                ))}
            </div>

            <footer className="order-card__footer">
                <span>Total</span>
                <strong>{formatMinorPrice(order.total_price_minor, order.currency)}</strong>
            </footer>
        </article>
    );
}

export default function OrdersPage() {
    const user = useAuthStore((state) => state.user);
    const accessToken = useAuthStore((state) => state.accessToken);
    const logout = useAuthStore((state) => state.logout);
    const navigate = useNavigate();
    const ordersQuery = useQuery({
        queryKey: ["orders", user?.id],
        queryFn: () => {
            if (!accessToken) throw new Error("Your session has expired.");
            return getOrders(accessToken);
        },
        enabled: Boolean(user && accessToken),
    });

    useEffect(() => {
        if (ordersQuery.error instanceof ApiError && ordersQuery.error.status === 401) {
            logout();
            navigate("/login", {
                replace: true,
                state: {
                    from: { pathname: "/orders" },
                    notice: "Your session has expired. Please sign in again to view your orders.",
                },
            });
        }
    }, [logout, navigate, ordersQuery.error]);

    if (ordersQuery.isPending) {
        return (
            <section className="container orders-page" aria-live="polite" aria-busy="true">
                <p className="orders-state">Loading your orders…</p>
            </section>
        );
    }

    if (ordersQuery.isError) {
        const expired = ordersQuery.error instanceof ApiError && ordersQuery.error.status === 401;
        return (
            <section className="container orders-page">
                <h1>Order history</h1>
                <div className="orders-state" role="alert">
                    <p>{expired ? "Your session has expired. Redirecting you to sign in…" : ordersQuery.error.message}</p>
                    {!expired && (
                        <button type="button" onClick={() => void ordersQuery.refetch()}>
                            Try again
                        </button>
                    )}
                </div>
            </section>
        );
    }

    const orders = ordersQuery.data ?? [];

    return (
        <section className="container orders-page">
            <h1>Order history</h1>
            {orders.length === 0 ? (
                <div className="orders-state orders-empty">
                    <PackageCheck aria-hidden="true" size={42} />
                    <h2>No orders yet</h2>
                    <p>Your completed purchases will appear here.</p>
                    <Link to="/products">Browse products</Link>
                </div>
            ) : (
                <div className="orders-list">
                    {orders.map((order) => <OrderCard key={order.order_id} order={order} />)}
                </div>
            )}
        </section>
    );
}