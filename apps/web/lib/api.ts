
// Types for Telegram WebApp
declare global {
    interface Window {
        Telegram?: {
            WebApp?: {
                initData: string;
                initDataUnsafe?: any;
                ready: () => void;
                expand: () => void;
                close: () => void;
                setHeaderColor: (color: string) => void;
                setBackgroundColor: (color: string) => void;
                openInvoice?: (url: string, callback: (status: string) => void) => void;
                showAlert?: (message: string) => void;
                HapticFeedback?: {
                    impactOccurred: (style: 'light' | 'medium' | 'heavy' | 'rigid' | 'soft') => void;
                };
            };
        };
    }
}

export type ApiError = {
    error: string;
    message: string;
};

export function getInitData(): string | null {
    if (typeof window !== 'undefined') {
        const tg = window.Telegram?.WebApp;
        if (tg && tg.initData) {
            return tg.initData;
        }
        // Fallback debug
        return localStorage.getItem('debug_initData');
    }
    return null;
}

export async function fetchAPI<T>(path: string, options: RequestInit = {}): Promise<T> {
    const headers: Record<string, string> = {
        'Content-Type': 'application/json',
        ...((options.headers as Record<string, string>) || {}),
    };

    // Auth Injection
    const initData = getInitData();
    if (initData) {
        headers['X-Telegram-Init-Data'] = initData;
        headers['Authorization'] = `tma ${initData}`;
    }

    // Ensure path starts with / logic
    // If caller passes "war/current", we prepend "/".
    // If caller passes "/war/current", we perform as is.
    // Prepend "/api" base.
    const cleanPath = path.startsWith('/') ? path : `/${path}`;

    let res: Response;
    try {
        res = await fetch(`/api${cleanPath}`, {
            ...options,
            headers,
        });
    } catch {
        const networkError: ApiError = {
            error: 'network_error',
            message: 'Game service is temporarily unavailable. Please try again in a moment.',
        };
        throw networkError;
    }

    if (!res.ok) {
        let errorBody: ApiError = {
            error: `http_${res.status}`,
            message: res.status >= 500
                ? 'Game service is temporarily unavailable. Please try again in a moment.'
                : `Request failed (${res.status}).`,
        };
        try {
            const contentType = res.headers.get('content-type') || '';
            if (contentType.includes('application/json')) {
                const parsed = await res.json();
                errorBody = {
                    error: parsed.error || errorBody.error,
                    message: parsed.message || errorBody.message,
                };
            }
        } catch {
            // Keep the normalized fallback above when proxies return non-JSON errors.
        }
        throw errorBody;
    }

    return res.json();
}
