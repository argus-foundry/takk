Release check
=============

*Italic*, _also italic_, **bold**, __Bold too__, ***both***, ~~struck~~ and ~struck once~, with **bold holding _italic_ inside**.
Names stay as written: snake_case_name, __init__.py, *.go, src/**/*.ts, 2*3*4 and https://example.test/_a_/*b*.
A line ending in two spaces  
breaks here, and \*escaped\* stays. &copy; &rarr; &#x1F600; and ``a ` tick``.

### Steps

1. First step with a second paragraph.

   This paragraph belongs to step one.

   ```sh
   make build test vet
   ```

   - nested bullet
     1) nested number
     - [x] done task
2. Second step <kbd>Ctrl</kbd>+<kbd>C</kbd>, H<sub>2</sub>O and x<sup>2</sup>

> Quoted text
> > nested quote with *emphasis*

> [!NOTE]
> A note with a [reference link][docs].

> [!TIP]
> A tip.

> [!IMPORTANT]
> Something important.

> [!WARNING]
> A warning with `code`.

> [!CAUTION]
> A caution.

| Format | Left | Centre | Right |
|---|:--|:-:|--:|
| *italic* | a | **b** | ~~c~~ |

    indented code *stays* literal

Links: <https://example.test/angle>, www.example.com, team@example.com and [inline](https://example.test/a "A title").
Images: ![remote chart](https://images.example.test/chart.png) and ![local shot](/tmp/shot.png)
Raw HTML stays text: <img src=x onerror=alert(1)> <b>not bold</b>

A claim with a footnote.[^1]

<details>
<summary>More *detail*</summary>

- hidden item
</details>

***

[docs]: https://example.test/docs
[^1]: The footnote, with `code`.
