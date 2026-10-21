;;; ewe-mode.el --- Major mode for Ewe, the relational companion language for CUE -*- lexical-binding: t; -*-

;; This file is not part of GNU Emacs.

;; Copyright (C) 2025 The Ewe Authors
;; SPDX-License-Identifier: MIT

;; Package-Requires: ((emacs "27.1"))
;; Keywords: languages

;;; Commentary:

;; Ewe programs are a small set of declarations over CUE expressions:
;;
;;   use cue "path" as alias
;;   protocol Name { relation name(arg: Type, ...) ... }
;;   object Name implements Proto { relation ... public relation ... }
;;   ask Goal [with { CUE }]
;;
;; Inside object bodies, relations are facts (Name(args)), rules
;; (Name(args) if { Goal ... }), fact sources (facts <CUE expression>),
;; and built-in relations (entails, refine, field, less).
;; CUE values and constraints appear as `cue { ... }' blocks, in
;; `with { ... }' clauses, or as ordinary CUE expressions; logical
;; variables are written `?name' and are distinct from CUE references
;; such as `alias.#Type'.
;;
;; Commands:
;;
;;   C-c C-c   `ewe-mode-check'  run `ewe check' on the file
;;   C-c C-r   `ewe-mode-run'    run `ewe run' (C-u adds --explain)
;;
;; Both use `compile', so `next-error' jumps to reported positions.

;;; Code:

(require 'font-lock)
(require 'compile)

(defgroup ewe nil
  "Major mode for Ewe, a relational reasoning language for CUE."
  :group 'languages
  :prefix "ewe-")

(defcustom ewe-indent-offset 4
  "Indent added for each level of Ewe nesting."
  :type 'integer
  :safe #'integerp)

(defcustom ewe-program (or (getenv "EWE") "ewe")
  "The ewe executable used by `ewe-mode-check' and `ewe-mode-run'.
Defaults to the EWE environment variable, or `ewe' on the PATH."
  :type 'string)

(defface ewe-face-keyword
  '((((class color) (background dark))  :foreground "LightBlue" :weight bold)
    (((class color) (background light)) :foreground "RoyalBlue4" :weight bold)
    (t :inherit font-lock-keyword-face))
  "Face for Ewe keywords: use, protocol, object, relation, facts, ask, if, with.")

(defface ewe-face-builtin
  '((((class color) (background dark))  :foreground "LightGoldenrod2")
    (((class color) (background light)) :foreground "DarkGoldenrod4")
    (t :inherit font-lock-builtin-face))
  "Face for built-in relations such as entails and refine.")

(defface ewe-face-variable
  '((((class color) (background dark))  :foreground "LightSalmon")
    (((class color) (background light)) :foreground "Firebrick")
    (t :inherit font-lock-variable-name-face))
  "Face for logical variables, written ?name.")

(defface ewe-face-type
  '((((class color) (background dark))  :foreground "Aquamarine")
    (((class color) (background light)) :foreground "SeaGreen")
    (t :inherit font-lock-type-face))
  "Face for CUE definitions such as infra.#Service, and declared names.")

(defface ewe-face-cue
  '((((class color) (background dark))  :foreground "MediumPurple")
    (((class color) (background light)) :foreground "Purple4")
    (t :inherit font-lock-constant-face))
  "Face for CUE embedded in Ewe programs (cue blocks, with clauses).")

(defvar ewe-mode-map
  (let ((map (make-sparse-keymap)))
    (define-key map (kbd "C-c C-c") #'ewe-mode-check)
    (define-key map (kbd "C-c C-r") #'ewe-mode-run)
    map)
  "Keymap for `ewe-mode'.")

;; Ewe shares CUE's lexical syntax, so its syntax table is Go-like.
(defvar ewe-mode-syntax-table
  (let ((table (make-syntax-table)))
    (modify-syntax-entry ?/ ". 124b" table) ; // comments
    (modify-syntax-entry ?* ". 23" table)
    (modify-syntax-entry ?\n "> b" table)
    (modify-syntax-entry ?\" "\"" table)
    (modify-syntax-entry ?' "\"" table)    ; CUE byte strings
    (modify-syntax-entry ?\\ "\\" table)
    (modify-syntax-entry ?? "_" table)     ; ?name is one logical variable
    (modify-syntax-entry ?# "_" table)     ; #Definition
    (modify-syntax-entry ?_ "_" table)
    (modify-syntax-entry ?$ "_" table)
    (dolist (c '(?+ ?- ?= ?< ?> ?& ?| ?! ?%))
      (modify-syntax-entry c "." table))
    table)
  "Syntax table for `ewe-mode'.")

(defconst ewe-keywords
  '("use" "cue" "as" "protocol" "object" "implements"
    "relation" "public" "facts" "ask" "if" "with")
  "Reserved words of Ewe declarations and goals.")

(defconst ewe-builtins '("entails" "refine" "field" "less")
  "Built-in relations.")

(defconst ewe--cue-block-re "\\_<\\(?:cue\\|with\\)\\_>[ \t]*{"
  "Opening of an embedded CUE struct.")

(defun ewe-mode--matching-brace (pos)
  "Return the position just past the brace that closes the one before POS.
Strings and comments are skipped. Return nil if the block is unclosed."
  (save-excursion
    (goto-char (1- pos))
    (condition-case nil
        (progn (forward-sexp) (point))
      (scan-error nil))))

(defun ewe-mode--match-cue-block (limit)
  "Font-lock matcher for the bodies of embedded CUE structs before LIMIT.
Sets match group 0 to the text between the braces."
  (let (found)
    (while (and (not found) (re-search-forward ewe--cue-block-re limit t))
      (let ((open (match-end 0)))
        (unless (nth 8 (save-excursion (syntax-ppss (match-beginning 0))))
          (let ((close (or (ewe-mode--matching-brace open) (point-max))))
            (set-match-data (list open (max open (1- close))))
            (setq found t)))))
    found))

(defvar font-lock-beg)
(defvar font-lock-end)

(defun ewe-mode--extend-region ()
  "Extend the font-lock region to cover whole top-level forms.
Embedded CUE blocks span many lines, so a change inside one must
refontify from its opening keyword."
  (let ((outer (car (nth 9 (save-excursion (syntax-ppss font-lock-beg))))))
    (when (and outer (< outer font-lock-beg))
      (setq font-lock-beg (save-excursion (goto-char outer) (line-beginning-position)))
      (let ((end (ewe-mode--matching-brace (1+ outer))))
        (when (and end (> end font-lock-end))
          (setq font-lock-end end)))
      t)))

(defconst ewe-font-lock-keywords
  `((,(regexp-opt ewe-keywords 'symbols) . 'ewe-face-keyword)
    (,(regexp-opt ewe-builtins 'symbols) . 'ewe-face-builtin)
    ("[?][A-Za-z_][A-Za-z0-9_]*" . 'ewe-face-variable)
    ("#[A-Za-z_][A-Za-z0-9_]*" . 'ewe-face-type)
    ("\\_<\\(?:protocol\\|object\\|implements\\|as\\)[ \t]+\\([A-Za-z_][A-Za-z0-9_]*\\)"
     1 'ewe-face-type)
    ("\\_<relation[ \t]+\\([A-Za-z_][A-Za-z0-9_]*\\)"
     1 font-lock-function-name-face)
    ;; Fact and rule heads at the start of a line, such as `reachable(...)'.
    ("^[ \t]*\\([A-Za-z_][A-Za-z0-9_]*\\)("
     1 font-lock-function-name-face)
    ;; Last, without override: CUE bodies keep the faces matched above.
    (ewe-mode--match-cue-block 0 'ewe-face-cue keep))
  "Highlighting for Ewe. See `font-lock-keywords'.")

(defun ewe-mode--indent-column ()
  "Return the column the current line should be indented to, or nil."
  (save-excursion
    (beginning-of-line)
    (let* ((ppss (syntax-ppss))
           (open-pos (nth 1 ppss)))
      (cond
       ((nth 3 ppss) nil)                ; inside a multi-line string
       ((null open-pos) 0)
       (t
        (let ((base (save-excursion (goto-char open-pos)
                                    (back-to-indentation)
                                    (current-column))))
          (if (looking-at "[ \t]*[])}]")
              base
            (+ base ewe-indent-offset))))))))

(defun ewe-mode-indent-line ()
  "Indent the current line as Ewe source.
A line beginning with a closing brace or parenthesis aligns with the line
that opened the block; other lines inside a block are indented one
`ewe-indent-offset' beyond it, and top-level declarations start at column
zero."
  (interactive)
  (let ((column (ewe-mode--indent-column)))
    (when column
      (if (<= (current-column) (current-indentation))
          (indent-line-to column)
        (save-excursion (indent-line-to column))))))

(defun ewe-mode--external (subcommand &rest args)
  "Run `ewe SUBCOMMAND ARGS... FILE' on the current file with `compile'."
  (let ((file (buffer-file-name)))
    (unless file
      (user-error "Ewe: buffer is not visiting a file"))
    (save-some-buffers (not compilation-ask-about-save)
                       (lambda () (eq (current-buffer) (get-file-buffer file))))
    (let ((default-directory (file-name-directory file)))
      (compilation-start
       (mapconcat #'shell-quote-argument
                  (append (list ewe-program subcommand)
                          (delq nil args)
                          (list (file-name-nondirectory file)))
                  " ")
       nil
       (lambda (_mode) (format "*ewe %s*" subcommand))))))

;;;###autoload
(defun ewe-mode-check ()
  "Run `ewe check' on the current file."
  (interactive)
  (ewe-mode--external "check"))

;;;###autoload
(defun ewe-mode-run (arg)
  "Run `ewe run' on the current file.
With prefix argument ARG, pass --explain."
  (interactive "P")
  (ewe-mode--external "run" (and arg "--explain")))

;;;###autoload
(define-derived-mode ewe-mode prog-mode "Ewe"
  "Major mode for Ewe, a relational reasoning language for CUE types
and values.

\\<ewe-mode-map>\\[ewe-mode-check] runs `ewe check' on the file;
\\[ewe-mode-run] runs `ewe run' (prefix argument adds --explain).
The ewe binary is `ewe-program'.

\\{ewe-mode-map}"
  :group 'ewe
  :syntax-table ewe-mode-syntax-table
  (setq-local font-lock-defaults '(ewe-font-lock-keywords nil nil))
  (setq-local font-lock-multiline t)
  (add-hook 'font-lock-extend-region-functions #'ewe-mode--extend-region nil t)
  (setq-local comment-start "// ")
  (setq-local comment-end "")
  (setq-local comment-start-skip "//+[ \t]*")
  (setq-local indent-line-function #'ewe-mode-indent-line)
  (setq-local indent-tabs-mode nil)
  (setq-local electric-indent-chars (append '(?} ?\)) electric-indent-chars))
  (setq-local imenu-generic-expression
              '(("Protocol" "^protocol[ \t]+\\([A-Za-z_][A-Za-z0-9_]*\\)" 1)
                ("Object" "^object[ \t]+\\([A-Za-z_][A-Za-z0-9_]*\\)" 1)
                ("Relation" "^[ \t]*\\(?:public[ \t]+\\)?relation[ \t]+\\([A-Za-z_][A-Za-z0-9_]*\\)" 1))))

;;;###autoload
(add-to-list 'auto-mode-alist '("\\.ewe\\'" . ewe-mode))

(provide 'ewe-mode)

;;; ewe-mode.el ends here
