type PlaceholderPageProps = {
  title: string
}

export function PlaceholderPage({ title }: PlaceholderPageProps) {
  return (
    <div>
      <h1 className="text-2xl font-semibold text-stone-900">{title}</h1>
      <p className="mt-2 text-stone-600">This page is not implemented yet.</p>
    </div>
  )
}
