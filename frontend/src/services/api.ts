export interface Product {
    id: number;
    name: string;
    slug: string;
    description: string | null;
    image_url: string | null;
    platform: string;
    region: string;
    category: string;
    min_price: number | null;
    currency: string | null;
}

export interface Offer {
    id: number;
    product_id: number;
    seller_id: number;
    seller_name: string;
    price: number;
    currency: string;
    available_stock: number;
}

export interface HomepageBanner {
    id: number;
    title: string;
    description: string;
    image_url: string;
    link_url: string;
}

export interface AuthUser {
    id: number;
    email: string;
}

export interface AuthLoginResponse extends AuthUser {
    access_token: string;
}

export interface CheckoutRequestItem {
    offer_id: number;
    quantity: number;
}

export interface CheckoutPurchasedItem extends CheckoutRequestItem {
    unit_price_minor: number;
    keys: string[];
}

export interface CheckoutOrder {
    order_id: number;
    total_price_minor: number;
    currency: string;
    items: CheckoutPurchasedItem[];
}

export interface OrderItem {
    product_id: number;
    product_name: string;
    seller_name: string;
    quantity: number;
    unit_price_minor: number;
    keys: string[];
}

export interface UserOrder {
    order_id: number;
    status: string;
    total_price_minor: number;
    currency: string;
    created_at: string;
    items: OrderItem[];
}

export type ProductSort = "price_asc" | "price_desc" | "name_asc";

export interface ProductQuery {
    platform?: string;
    region?: string;
    min_price?: number;
    max_price?: number;
    sort?: ProductSort;
    search?: string;
}

export class ApiError extends Error {
    readonly status: number;

    constructor(message: string, status: number) {
        super(message);
        this.name = "ApiError";
        this.status = status;
    }
}

const API_BASE_URL = (import.meta.env.VITE_API_URL || "http://localhost:8080").replace(/\/+$/, "");

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
    const headers = new Headers(options.headers);
    if (options.body && !headers.has("Content-Type")) {
        headers.set("Content-Type", "application/json");
    }

    const response = await fetch(`${API_BASE_URL}${path}`, { ...options, headers });

    if (!response.ok) {
        const body: unknown = await response.json().catch(() => null);
        const message =
            typeof body === "object" && body !== null && "error" in body && typeof body.error === "string"
                ? body.error
                : `Request failed with status ${response.status}`;

        throw new ApiError(message, response.status);
    }

    return response.json() as Promise<T>;
}

export function getProducts(query: ProductQuery = {}): Promise<Product[]> {
    const params = new URLSearchParams();

    for (const [key, value] of Object.entries(query)) {
        if (value !== undefined && value !== "") {
            params.set(key, String(value));
        }
    }

    const search = params.size > 0 ? `?${params.toString()}` : "";
    return request<Product[]>(`/api/products${search}`);
}

export function getProduct(id: number): Promise<Product> {
    return request<Product>(`/api/products/${id}`);
}

export function getProductOffers(productId: number): Promise<Offer[]> {
    return request<Offer[]>(`/api/products/${productId}/offers`, { cache: "no-store" });
}

export function getHomepageBanner(): Promise<HomepageBanner> {
    return request<HomepageBanner>("/api/homepage/banner");
}

export function getBestSellers(): Promise<Product[]> {
    return request<Product[]>("/api/homepage/best-sellers");
}

export function getDeals(): Promise<Product[]> {
    return request<Product[]>("/api/homepage/deals");
}

export function registerUser(email: string, password: string): Promise<AuthUser> {
    return request<AuthUser>("/api/auth/register", {
        method: "POST",
        body: JSON.stringify({ email, password }),
    });
}

export function loginUser(email: string, password: string): Promise<AuthLoginResponse> {
    return request<AuthLoginResponse>("/api/auth/login", {
        method: "POST",
        body: JSON.stringify({ email, password }),
    });
}

export function getCurrentUser(accessToken: string): Promise<AuthUser> {
    return request<AuthUser>("/api/auth/me", {
        headers: { Authorization: `Bearer ${accessToken}` },
    });
}

export function createCheckout(
    items: CheckoutRequestItem[],
    accessToken: string,
    idempotencyKey: string,
): Promise<CheckoutOrder> {
    return request<CheckoutOrder>("/api/checkout", {
        method: "POST",
        headers: {
            Authorization: `Bearer ${accessToken}`,
            "Idempotency-Key": idempotencyKey,
        },
        body: JSON.stringify({ items }),
    });
}

export function getOrders(accessToken: string): Promise<UserOrder[]> {
    return request<UserOrder[]>("/api/orders", {
        headers: { Authorization: `Bearer ${accessToken}` },
    });
}
