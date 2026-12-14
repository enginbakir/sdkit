# The pages model

One JSON file, `<project-dir>/work/design/<id>/pages.json`, written by the `page-modeler`; `sdkit design build` copies it to `designs/<id>/pages.json` and renders `designs/<id>/process.md` from it. Keys are in this order; unknown keys are rejected.

```json
{
  "spec": "login",
  "title": "Giriş",
  "start": "login",
  "pages": [
    {"id": "login", "name": "Giriş sayfası", "purpose": "Kullanıcı e-posta ve parolasıyla giriş yapar", "acs": ["AC-login-1"],
     "elements": [
       {"id": "email", "type": "text-field", "label": "E-posta"},
       {"id": "password", "type": "password-field", "label": "Parola"},
       {"id": "error", "type": "message", "label": "Hatalı girişte formun üstünde hata mesajı", "acs": ["AC-login-2"]},
       {"id": "submit", "type": "button", "label": "Giriş yap",
        "action": "Bilgileri gönderir", "result": "Başarılıysa ana sayfa, hatalıysa hata mesajı", "to": "home", "acs": ["AC-login-1"]},
       {"id": "forgot", "type": "link", "label": "Parolamı unuttum", "to": "reset"}]},
    {"id": "home", "name": "Ana sayfa", "purpose": "Kullanıcı girişten sonra buraya gelir",
     "elements": [{"id": "welcome", "type": "message", "label": "Hoş geldiniz"}]}
  ],
  "noUI": ["AC-login-7"]
}
```

## Rules (`sdkit design check` enforces them)

- `spec` is the spec id. `start` is the page a person meets first. Ids (pages, and elements within a page) are letters, digits and `_`, starting with a letter.
- A page has a name, a purpose (a sentence: what the person does here) and at least one element.
- Element types: `text-field`, `password-field`, `textarea`, `select`, `checkbox`, `radio`, `button`, `link`, `message` (text the person reads: a title, a hint, an error, a confirmation), `list`, `table`, `image`. Every element has a `label`: what the person sees.
- A `button` has `action` (what using it does) and `result` (what follows, the failure case included). A `button` or `link` that moves the person to another page names it in `to`; a button that keeps them on the page leaves `to` out; a `link` always has `to`. Only a button or a link has `to`, and never to its own page.
- Every page is reachable from `start` by following the `to` of buttons and links. A loop back (to the form after an error) is normal.
- Traceability: every AC `sdkit design acs` lists is on a page (`acs` of the page or of one of its elements) or in `noUI`, never both; no AC the spec does not define or has withdrawn is cited.
- A warning above 15 pages.

## What is not here

No system lane, no system step, no actor, no flowchart of the business process. Whatever happens without a screen (a check, a job, an e-mail) is the `result` of the element that triggers it, in a few words. The designer gets the pages, what is on them, what each element does and where it leads; how the work is done behind the screen is in the spec.

## What the output is for

`process.md` shows the way between the pages as a Mermaid diagram, which GitHub draws in the pull request, and a table per page: element, type, what it does, the result, where it goes, the AC. `design.meta.json` records the spec version and hash the design was built from, so a later spec change shows up as STALE. The files are generated and checked byte for byte: change `pages.json` and run `sdkit design build`, never edit them.

This is orientation for the designer. It says which screens the work needs, what is on them and how a person moves between them; it does not say what they look like.
