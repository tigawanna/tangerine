import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Separator } from "@/components/ui/separator";
import { useAuthActions, useSession } from "@/data-access-layer/auth/session";
import { Github, Loader2 } from "lucide-react";
import { type FormEvent, useState } from "react";

/**
 * Desktop sign-in: Go opens apps/web /auth in the system browser and waits on
 * the 127.0.0.1 loopback. The paste box is the fallback when the browser
 * could not reach the loopback (the web page shows the token then).
 */
export function SignInScreen() {
  const { data: session } = useSession();
  const { startSignIn, cancelSignIn } = useAuthActions();
  const pending = session?.pending ?? false;
  const error = session?.error || startSignIn.error?.message;

  return (
    <main className="grid min-h-screen place-items-center p-4 md:p-8">
      <Card className="w-full max-w-md">
        <CardHeader className="gap-2 text-center">
          <CardTitle className="font-serif text-3xl">Tangerine</CardTitle>
          <CardDescription>
            Sign in with GitHub in your browser. You will come back here automatically.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <SignInButton
            pending={pending}
            starting={startSignIn.isPending}
            onStart={() => startSignIn.mutate()}
            onCancel={() => cancelSignIn.mutate()}
          />
          {error ? (
            <p role="alert" className="text-error text-sm" data-test="sign-in-error">
              {error}
            </p>
          ) : null}
          <Separator />
          <PasteTokenForm />
        </CardContent>
      </Card>
    </main>
  );
}

type SignInButtonProps = {
  pending: boolean;
  starting: boolean;
  onStart: () => void;
  onCancel: () => void;
};

function SignInButton({ pending, starting, onStart, onCancel }: SignInButtonProps) {
  if (!pending) {
    return (
      <Button size="lg" onClick={onStart} disabled={starting} data-test="sign-in-github">
        <Github />
        Sign in with GitHub
      </Button>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <Button size="lg" disabled data-test="sign-in-waiting">
        <Loader2 className="animate-spin" />
        Waiting for the browser…
      </Button>
      <div className="flex justify-center gap-2">
        <Button variant="ghost" size="sm" onClick={onStart} data-test="sign-in-reopen">
          Open browser again
        </Button>
        <Button variant="ghost" size="sm" onClick={onCancel} data-test="sign-in-cancel">
          Cancel
        </Button>
      </div>
    </div>
  );
}

function PasteTokenForm() {
  const { pasteToken } = useAuthActions();
  const [token, setToken] = useState("");

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (token.trim()) pasteToken.mutate(token);
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <label htmlFor="paste-token" className="text-base-content/70 text-xs">
        Browser could not hand back? Paste the code it shows.
      </label>
      <div className="flex gap-2">
        <input
          id="paste-token"
          className="input input-sm grow"
          value={token}
          onChange={(event) => setToken(event.target.value)}
          placeholder="Sign-in code"
          autoComplete="off"
          data-test="paste-token-input"
        />
        <Button
          type="submit"
          size="sm"
          variant="outline"
          disabled={!token.trim() || pasteToken.isPending}
          data-test="paste-token-submit"
        >
          Continue
        </Button>
      </div>
      {pasteToken.error ? (
        <p role="alert" className="text-error text-xs">
          {pasteToken.error.message}
        </p>
      ) : null}
    </form>
  );
}
