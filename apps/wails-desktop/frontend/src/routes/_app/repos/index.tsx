import { createFileRoute } from "@tanstack/react-router";
import { RepoList } from "../-components/RepoList";

export const Route = createFileRoute("/_app/repos/")({
  component: () => <RepoList relation="owner" title="Repositories" />,
});
