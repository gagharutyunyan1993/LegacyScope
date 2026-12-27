       IDENTIFICATION DIVISION.
       PROGRAM-ID. LEDGER.
      * COBOL is not supported, so this program is listed but not read.
       DATA DIVISION.
       LINKAGE SECTION.
       01  LK-ORDER-ID          PIC S9(9) COMP-5.
       01  LK-AMOUNT            PIC S9(9)V99 COMP-3.
       PROCEDURE DIVISION USING LK-ORDER-ID LK-AMOUNT.
           DISPLAY "LEDGER ENTRY " LK-ORDER-ID.
           GOBACK.
