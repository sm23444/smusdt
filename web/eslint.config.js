import js from '@eslint/js'
import globals from 'globals'
import hooks from 'eslint-plugin-react-hooks'
import refresh from 'eslint-plugin-react-refresh'
import ts from 'typescript-eslint'
export default [{ignores:['dist']},js.configs.recommended,...ts.configs.recommended,{files:['src/**/*.{ts,tsx}'],languageOptions:{globals:globals.browser},plugins:{'react-hooks':hooks,'react-refresh':refresh}, rules:{'react-hooks/rules-of-hooks':'error','react-hooks/exhaustive-deps':'warn','react-refresh/only-export-components':'off'}}]
