import type { Metadata } from 'next';
import './globals.css';
import { FilterProvider } from '@/components/FilterContext';
import { AppShell } from '@/components/AppShell';

export const metadata: Metadata = {
  title: 'VeloCost — Real-Time Multi-Cloud Kubernetes FinOps',
  description: 'High-speed ClickHouse-backed Kubernetes cost allocation, GPU telemetry, and rightsizing platform.',
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className="dark">
      <body className="min-h-screen bg-[#060911] text-slate-100 antialiased">
        <FilterProvider>
          <AppShell>{children}</AppShell>
        </FilterProvider>
      </body>
    </html>
  );
}
