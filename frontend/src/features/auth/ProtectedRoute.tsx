import { Navigate, Outlet, useLocation } from "react-router-dom";
import { useAuthStore } from "./authStore";

export default function ProtectedRoute() {
    const location = useLocation();
    const status = useAuthStore((state) => state.status);
    const sessionError = useAuthStore((state) => state.sessionError);
    const validateSession = useAuthStore((state) => state.validateSession);

    if (status === "checking") {
        return (
            <section className="container auth-page" aria-live="polite" aria-busy="true">
                <p className="auth-status">Checking your session…</p>
            </section>
        );
    }

    if (status === "unavailable") {
        return (
            <section className="container auth-page">
                <p className="auth-status" role="alert">{sessionError}</p>
                <button className="auth-submit" type="button" onClick={() => void validateSession()}>
                    Try again
                </button>
            </section>
        );
    }

    if (status !== "authenticated") {
        return <Navigate to="/login" replace state={{ from: location }} />;
    }

    return <Outlet />;
}