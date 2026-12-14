import { createFileRoute } from "@tanstack/react-router";
import { StarredReposList } from "../-components/StarredReposList";

export const Route = createFileRoute("/_app/stars/")({
  component: () => <StarredReposList />,
});
