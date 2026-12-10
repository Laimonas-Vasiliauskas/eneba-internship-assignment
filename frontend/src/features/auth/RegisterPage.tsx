import { useState } from "react";
import { Link, Navigate } from "react-router-dom";
import { ApiError, registerUser } from "../../services/api";
import { useAuthStore } from "./authStore";
import { isValidEmail, normalizeEmail, validatePassword } from "./validation";
import "./auth.css";

export default function RegisterPage() {
    const status = useAuthStore((state) => state.status);
    const [email, setEmail] = useState("");
    const [password, setPassword] = useState("");
    const [confirmPassword, setConfirmPassword] = useState("");
    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [registeredEmail, setRegisteredEmail] = useState<string | null>(null);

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

        if (password !== confirmPassword) {
            setError("Passwords do not match.");
            return;
        }

        setError(null);
        setIsSubmitting(true);
        try {
            await registerUser(normalizedEmail, password);
            setRegisteredEmail(normalizedEmail);
        } catch (requestError) {
            setError(
                requestError instanceof ApiError
                    ? requestError.message
                    : "Unable to create your account right now. Please try again.",
            );
        } finally {
            setIsSubmitting(false);
        }
    }

    if (registeredEmail) {
        return (
            <div className="container auth-page">
                <section className="auth-card" aria-labelledby="register-success-title">
                    <h1 id="register-success-title">Account created</h1>
                    <p className="auth-notice" role="status">
                        Your account for {registeredEmail} is ready. Log in to continue.
                    </p>
                    <Link
                        className="auth-submit auth-submit-link"
                        to="/login"
                        state={{ email: registeredEmail, notice: "Your account was created. Please log in." }}
                    >
                        Go to log in
                    </Link>
                </section>
            </div>
        );
    }

    return (
        <div className="container auth-page">
            <section className="auth-card" aria-labelledby="register-title">
                <h1 id="register-title">Create your account</h1>
                <p className="auth-intro">Register to continue shopping.</p>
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
                            autoComplete="new-password"
                            value={password}
                            onChange={(event) => setPassword(event.target.value)}
                            required
                            aria-describedby="password-guidance"
                            aria-invalid={Boolean(error)}
                        />
                        <span className="auth-help" id="password-guidance">
                            At least 8 characters and no more than 72 UTF-8 bytes.
                        </span>
                    </label>
                    <label className="auth-field">
                        <span>Confirm password</span>
                        <input
                            type="password"
                            name="confirm-password"
                            autoComplete="new-password"
                            value={confirmPassword}
                            onChange={(event) => setConfirmPassword(event.target.value)}
                            required
                            aria-invalid={Boolean(error)}
                        />
                    </label>
                    {error && <p className="auth-error" role="alert">{error}</p>}
                    <button className="auth-submit" type="submit" disabled={isSubmitting}>
                        {isSubmitting ? "Creating account…" : "Create account"}
                    </button>
                </form>
                <p className="auth-switch">
                    Already have an account? <Link to="/login">Log in</Link>
                </p>
            </section>
        </div>
    );
}