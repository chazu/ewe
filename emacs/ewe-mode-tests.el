;;; ewe-mode-tests.el --- Tests for ewe-mode -*- lexical-binding: t; -*-

;; Run from the repository root:
;;   emacs -Q --batch -L emacs -l emacs/ewe-mode-tests.el -f ert-run-tests-batch-and-exit

;;; Code:

(require 'ert)
(require 'ewe-mode)
(require 'imenu)

(defconst ewe-mode-tests--example
  (expand-file-name "../lang-examples/first-milestone.ewe"
                    (file-name-directory (or load-file-name buffer-file-name))))

(defconst ewe-mode-tests--trace-example
  (expand-file-name "../lang-examples/trace/deleted-users-stay-gone.ewe"
                    (file-name-directory (or load-file-name buffer-file-name))))

(defmacro ewe-mode-tests--with-buffer (text &rest body)
  "Run BODY in an `ewe-mode' buffer containing TEXT, fully fontified."
  (declare (indent 1))
  `(with-temp-buffer
     (insert ,text)
     (ewe-mode)
     (font-lock-ensure)
     (goto-char (point-min))
     ,@body))

(defun ewe-mode-tests--face-at (needle)
  "Return the face at the first occurrence of NEEDLE."
  (goto-char (point-min))
  (search-forward needle)
  (get-text-property (match-beginning 0) 'face))

(ert-deftest ewe-mode-auto-mode ()
  (should (eq (cdr (assoc "\\.ewe\\'" auto-mode-alist)) 'ewe-mode)))

(ert-deftest ewe-mode-reindents-example-unchanged ()
  (let ((original (with-temp-buffer
                    (insert-file-contents ewe-mode-tests--example)
                    (buffer-string))))
    (with-temp-buffer
      (insert original)
      (ewe-mode)
      (goto-char (point-min))
      (while (not (eobp))
        (unless (looking-at "[ \t]*$") (ewe-mode-indent-line))
        (forward-line 1))
      (should (equal (buffer-string) original)))))

(ert-deftest ewe-mode-reindents-trace-example-unchanged ()
  (let ((original (with-temp-buffer
                    (insert-file-contents ewe-mode-tests--trace-example)
                    (buffer-string))))
    (with-temp-buffer
      (insert original)
      (ewe-mode)
      (goto-char (point-min))
      (while (not (eobp))
        (unless (looking-at "[ \t]*$") (ewe-mode-indent-line))
        (forward-line 1))
      (should (equal (buffer-string) original)))))

(ert-deftest ewe-mode-indents-from-flat ()
  (ewe-mode-tests--with-buffer
      "object o implements P {\nr(?x) if {\ns.f(?x, cue {\na: 1\n})\n}\n}\n"
    (indent-region (point-min) (point-max))
    (should (equal (buffer-string)
                   (concat "object o implements P {\n"
                           "    r(?x) if {\n"
                           "        s.f(?x, cue {\n"
                           "            a: 1\n"
                           "        })\n"
                           "    }\n"
                           "}\n")))))

(ert-deftest ewe-mode-faces ()
  (ewe-mode-tests--with-buffer
      (concat "// note with ?x\n"
              "use cue \"p\" as infra\n"
              "protocol Inventory {\n"
              "    relation service(id: string, d: infra.#Service)\n"
              "}\n"
              "object o implements Inventory {\n"
              "    facts infra.recorded\n"
              "    k(?id) if { entails(?id, infra.#Prod) }\n"
              "    j(?i) if { field(?u, \"id\", ?i); less(1, 2) }\n"
              "    service(\"a\", cue {\n"
              "        replicas: 3\n"
              "    })\n"
              "}\n"
              "ask o.k(?id) with {\n"
              "    work_limit: 1\n"
              "}\n")
    (should (eq (ewe-mode-tests--face-at "note") 'font-lock-comment-face))
    (should (eq (ewe-mode-tests--face-at "protocol") 'ewe-face-keyword))
    (should (eq (ewe-mode-tests--face-at "Inventory") 'ewe-face-type))
    (should (eq (ewe-mode-tests--face-at "service(") 'font-lock-function-name-face))
    (should (eq (ewe-mode-tests--face-at "#Service") 'ewe-face-type))
    (should (eq (ewe-mode-tests--face-at "facts") 'ewe-face-keyword))
    (should (eq (ewe-mode-tests--face-at "entails") 'ewe-face-builtin))
    (should (eq (ewe-mode-tests--face-at "field") 'ewe-face-builtin))
    (should (eq (ewe-mode-tests--face-at "less") 'ewe-face-builtin))
    (should (eq (ewe-mode-tests--face-at "?id") 'ewe-face-variable))
    (should (eq (ewe-mode-tests--face-at "\"p\"") 'font-lock-string-face))
    (should (eq (ewe-mode-tests--face-at "replicas") 'ewe-face-cue))
    (should (eq (ewe-mode-tests--face-at "work_limit") 'ewe-face-cue))))

(ert-deftest ewe-mode-imenu ()
  (ewe-mode-tests--with-buffer
      "protocol P {\n    relation r(x: int)\n}\nobject o implements P {\n    public relation q(x: int)\n}\n"
    (let ((index (imenu--generic-function imenu-generic-expression)))
      (should (assoc "P" (cdr (assoc "Protocol" index))))
      (should (assoc "o" (cdr (assoc "Object" index))))
      (should (assoc "q" (cdr (assoc "Relation" index)))))))

(ert-deftest ewe-mode-comments ()
  (ewe-mode-tests--with-buffer "ask o.r(1)\n"
    (comment-region (point-min) (point-max))
    (should (equal (buffer-string) "// ask o.r(1)\n"))))

;;; ewe-mode-tests.el ends here
