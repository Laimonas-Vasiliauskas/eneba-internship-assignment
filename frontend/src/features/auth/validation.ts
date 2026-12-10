export function normalizeEmail(email: string): string {
    return email.trim().toLowerCase();
}

export function isValidEmail(email: string): boolean {
    return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email);
}

export function validatePassword(password: string): string | null {
    if ([...password].length < 8) {
        return "Password must be at least 8 characters long.";
    }

    if (new TextEncoder().encode(password).byteLength > 72) {
        return "Password must not exceed 72 bytes.";
    }

    return null;
}