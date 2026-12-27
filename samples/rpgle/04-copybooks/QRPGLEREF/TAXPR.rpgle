      * Column-limited copybook. Free-form declarations are supported.
      /COPY QRPGLEREF,ROUNDPR

       dcl-c STANDARD_RATE 0.2;

       dcl-pr calcTax extpgm('TAXCALC');
         amount packed(11:2) const;
         tax packed(11:2);
       end-pr;

      * The fixed-format prototype below is not supported.
     DformatRate       PR                  EXTPGM('FMTRATE')
     D  rate                          5P 3 CONST
