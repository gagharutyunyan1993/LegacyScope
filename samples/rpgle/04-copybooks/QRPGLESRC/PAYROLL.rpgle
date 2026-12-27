      * INTENTIONALLY INVALID: this program includes complete programs.
      * It is fixed-format and is skipped as a whole, so its /COPY
      * directives must not change the roles of other files.
     HDFTACTGRP(*NO)
     FEMPLOYEE  IF   E           K DISK
      /COPY QRPGLESRC,PAYUTIL
      /COPY QRPGLESRC,BONUS
     C                   READ      EMPLOYEE
     C                   SETON                                        LR
