# A local source

For the person who writes a project's files: every key of a source file of type `local`.

| Key | Described |
|---|---|
| `type` | [A source file](project-layout.md#a-source-file) |
| `root` | [The root](#the-root) |

## The root

```yaml
# sources/sales_share.yaml
type: local
root: /mnt/sales_share
```

**`root` is the folder the files are under,** and its one key. It is an absolute path on the machine scoot runs on, or of a share mounted there, and may be a reference to a variable. A source of type `local` takes no other key and has no secret. In the image the folder has to be mounted into the container. `root` is then the folder's path inside the container: [Give the image the other pages' commands](../how-to/install-scoot.md#give-the-image-the-other-pages-commands).
