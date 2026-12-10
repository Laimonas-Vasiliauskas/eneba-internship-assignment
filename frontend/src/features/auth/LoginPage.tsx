import { useState } from "react";
import { Link, Navigate, useLocation, useNavigate } from "react-router-dom";
import { ApiError } from "../../services/api";
import { useAuthStore } from "./authStore";
import { isValidEmail, normalizeEmail, validatePassword } from "./validation";
import "./auth.css";

interface LoginLocationState {
    email?: string;
    notice?: string;
    from?: { pathname?: string };
}

export default function LoginPage() {
    const location = useLocation();
    const navigate = useNavigate();
    const locationState = location.state as LoginLocationState | null;
    const login = useAuthStore((state) => state.login);
    const status = useAuthStore((state) => state.status);
    const [email, setEmail] = useState(locationState?.email ?? "");
    const [password, setPassword] = useState("");
    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);

    if (status === "authenticated") {
        return <Navigate to="/" replace />;
    }

    async function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
        event.preventDefault();
        const normalizedEmail = normalizeEmail(email);
        if (!isValidEmail(normalizedEmail)) {
            setError("Enter a valid email address.");
            return;
        }

        const passwordError = validatePassword(password);
        if (passwordError) {
            setError(passwordError);
            return;
        }

        setError(null);
        setIsSubmitting(true);
        try {
            await login(normalizedEmail, password);
            const destination = locationState?.from?.pathname;
            navigate(destination && destination !== "/login" ? destination : "/", { replace: true });
        } catch (requestError) {
            setError(
                requestError instanceof ApiError
                    ? requestError.message
                    : "Unable to log in right now. Please try again.",
            );
        } finally {
            setIsSubmitting(false);
        }
    }

    return (
        <div className="container auth-page">
            <section className="auth-card" aria-labelledby="login-title">
                <h1 id="login-title">Log in</h1>
                <p className="auth-intro">Welcome back. Sign in to your account.</p>
                {locationState?.notice && <p className="auth-notice" role="status">{locationState.notice}</p>}
                <form className="auth-form" onSubmit={handleSubmit} noValidate>
                    <label className="auth-field">
                        <span>Email</span>
                        <input
                            type="email"
                            name="email"
                            autoComplete="email"
                            value={email}
                            onChange={(event) => setEmail(event.target.value)}
                            required
                            aria-invalid={Boolean(error)}
                        />
                    </label>
                    <label className="auth-field">
                        <span>Password</span>
                        <input
                            type="password"
                            name="password"
                            autoComplete="current-password"
                            value={password}
                            onChange={(event) => setPassword(event.target.value)}
                            required
                            aria-invalid={Boolean(error)}
                        />
                    </label>
                    {error && <p className="auth-error" role="alert">{error}</p>}
                    <button className="auth-submit" type="submit" disabled={isSubmitting}>
                        {isSubmitting ? "Logging in…" : "Log in"}
                    </button>
                </form>
                <p className="auth-switch">
                    New to Eneba? <Link to="/register">Create an account</Link>
                </p>
            </section>
        </div>
    );
}