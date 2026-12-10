import { createBrowserRouter } from "react-router-dom";
import MainLayout from "../components/layout/MainLayout";
import HomePage from "../features/home/HomePage";
import ProductCatalogPage from "../features/products/ProductCatalogPage";
import ProductDetailsPage from "../features/products/ProductDetailsPage";
import LoginPage from "../features/auth/LoginPage";
import RegisterPage from "../features/auth/RegisterPage";
import ProtectedRoute from "../features/auth/ProtectedRoute";
import CartPage from "../features/cart/CartPage";
import CheckoutPage from "../features/checkout/CheckoutPage";
import OrdersPage from "../features/orders/OrdersPage";

export const router = createBrowserRouter([
    {
        element: <MainLayout />,
        children: [
            {
                path: "/",
                element: <HomePage />,
            },
            {
                path: "/products",
                element: <ProductCatalogPage />,
            },
            {
                path: "/products/:id",
                element: <ProductDetailsPage />,
            },
            {
                path: "/login",
                element: <LoginPage />,
            },
            {
                path: "/register",
                element: <RegisterPage />,
            },
            {
                path: "/cart",
                element: <CartPage />,
            },
            {
                element: <ProtectedRoute />,
                children: [
                    {
                        path: "/checkout",
                        element: <CheckoutPage />,
                    },
                    {
                        path: "/orders",
                        element: <OrdersPage />,
                    },
                ],
            },
        ],
    },
]);