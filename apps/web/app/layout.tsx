import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
    title: "Global Tap War",
    description: "Telegram Mini App",
};

export default function RootLayout({
    children,
}: Readonly<{
    children: React.ReactNode;
}>) {
    return (
        <html lang="en">
            <body style={{ margin: 0, padding: 0, fontFamily: 'system-ui, sans-serif' }}>
                {children}
            </body>
        </html>
    );
}
