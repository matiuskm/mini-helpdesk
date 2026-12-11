import { redirect } from "next/navigation";

// Sementara: halaman root locale belum ada (login/dashboard menyusul di P-01).
// Redirect ke halaman design agar `/id` dan `/en` tidak 404 dan HEALTHCHECK container lolos.
export default async function LocaleHome({ params }: { params: Promise<{ locale: string }> }) {
  const { locale } = await params;
  redirect(`/${locale}/design`);
}
