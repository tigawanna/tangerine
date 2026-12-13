import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

/** Placeholder for sidebar sections not built yet. */
export function ComingSoon({ title }: { title: string }) {
  return (
    <Card className="max-w-xl">
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        <CardDescription>Not built yet.</CardDescription>
      </CardHeader>
    </Card>
  );
}
