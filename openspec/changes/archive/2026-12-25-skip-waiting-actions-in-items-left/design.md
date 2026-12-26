## Decisions

- Only the built-in action kind is affected. Todos never counted.
- The page already derives the number from loaded items, so a cleared trigger raises it on the next live update.
- The band uses the existing `ready` count for actions, which already leaves out pending triggers.
- Zero is the only state that could read as "all done", so the waiting note appears only there. Waiting actions otherwise stay in the Actions tab with their **Later** mark.
