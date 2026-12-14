import { createFileRoute } from "@tanstack/react-router";
import { RepoList } from "../-components/RepoList";

export const Route = createFileRoute("/_app/stars/")({
  component: () => <RepoList relation="star" title="Starred" />,
});
